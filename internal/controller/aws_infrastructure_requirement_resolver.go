package controller

import (
	"context"
	"fmt"
	"strings"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancing"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancing/types"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	infrastructureResourceTypeSecurityGroup    = "SecurityGroup"
	infrastructureResourceTypeNetworkInterface = "NetworkInterface"
	infrastructureResourceTypeLoadBalancer     = "LoadBalancer"

	infrastructureRoleClusterSecurityGroup   = "ClusterSecurityGroup"
	infrastructureRoleClusterWorkloadNetwork = "ClusterWorkloadNetwork"
	infrastructureRoleClusterIngress         = "ClusterIngress"

	infrastructureOwnershipConfirmed = "Confirmed"
)

type EKSClient interface {
	DescribeCluster(
		ctx context.Context,
		params *eks.DescribeClusterInput,
		optFns ...func(*eks.Options),
	) (*eks.DescribeClusterOutput, error)
}

type EC2Client interface {
	DescribeNetworkInterfaces(
		ctx context.Context,
		params *ec2.DescribeNetworkInterfacesInput,
		optFns ...func(*ec2.Options),
	) (*ec2.DescribeNetworkInterfacesOutput, error)

	DescribeSecurityGroups(
		ctx context.Context,
		params *ec2.DescribeSecurityGroupsInput,
		optFns ...func(*ec2.Options),
	) (*ec2.DescribeSecurityGroupsOutput, error)
}

type ELBClient interface {
	DescribeLoadBalancers(
		ctx context.Context,
		params *elasticloadbalancing.DescribeLoadBalancersInput,
		optFns ...func(*elasticloadbalancing.Options),
	) (*elasticloadbalancing.DescribeLoadBalancersOutput, error)

	DescribeTags(
		ctx context.Context,
		params *elasticloadbalancing.DescribeTagsInput,
		optFns ...func(*elasticloadbalancing.Options),
	) (*elasticloadbalancing.DescribeTagsOutput, error)
}

type EKSClientFactory func(aws.Config) EKSClient
type EC2ClientFactory func(aws.Config) EC2Client
type ELBClientFactory func(aws.Config) ELBClient

type AWSInfrastructureRequirementResolver struct {
	Client              client.Client
	AWSIdentityProvider AWSIdentityProvider
	EKSClientFactory    EKSClientFactory
	EC2ClientFactory    EC2ClientFactory
	ELBClientFactory    ELBClientFactory
}

func NewAWSInfrastructureRequirementResolver(
	kubeClient client.Client,
	identityProvider AWSIdentityProvider,
) *AWSInfrastructureRequirementResolver {
	return &AWSInfrastructureRequirementResolver{
		Client:              kubeClient,
		AWSIdentityProvider: identityProvider,
		EKSClientFactory: func(cfg aws.Config) EKSClient {
			return eks.NewFromConfig(cfg)
		},
		EC2ClientFactory: func(cfg aws.Config) EC2Client {
			return ec2.NewFromConfig(cfg)
		},
		ELBClientFactory: func(cfg aws.Config) ELBClient {
			return elasticloadbalancing.NewFromConfig(cfg)
		},
	}
}

func (r *AWSInfrastructureRequirementResolver) Resolve(
	ctx context.Context,
	environment *unstructured.Unstructured,
	requirements []platformv1alpha1.InfrastructureRequirement,
	_ map[string]string,
) (map[string]platformv1alpha1.InfrastructureResourceList, error) {
	region, found, err := unstructured.NestedString(
		environment.Object,
		"spec",
		"target",
		"region",
	)
	if err != nil {
		return nil, fmt.Errorf(
			"read target region for ArmoniKEnvironment %q: %w",
			environment.GetName(),
			err,
		)
	}
	if !found || region == "" {
		return nil, fmt.Errorf(
			"ArmoniKEnvironment %q does not define spec.target.region",
			environment.GetName(),
		)
	}

	clusterName, found, err := unstructured.NestedString(
		environment.Object,
		"status",
		"platform",
		"kubernetes",
		"clusterName",
	)
	if err != nil {
		return nil, fmt.Errorf(
			"read Kubernetes cluster name for ArmoniKEnvironment %q: %w",
			environment.GetName(),
			err,
		)
	}
	if !found || clusterName == "" {
		return nil, fmt.Errorf(
			"ArmoniKEnvironment %q does not publish status.platform.kubernetes.clusterName",
			environment.GetName(),
		)
	}

	roleARN, err := managementPlaneAWSRoleARN(ctx, r.Client)
	if err != nil {
		return nil, err
	}

	if r.AWSIdentityProvider == nil {
		return nil, fmt.Errorf("AWS identity provider is not configured")
	}

	cfg, err := r.AWSIdentityProvider.configForRole(
		ctx,
		roleARN,
		region,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"configure AWS identity for environment %q: %w",
			environment.GetName(),
			err,
		)
	}

	resources := make(
		map[string]platformv1alpha1.InfrastructureResourceList,
		len(requirements),
	)

	for _, requirement := range requirements {
		switch {
		case requirement.ResourceType == infrastructureResourceTypeSecurityGroup &&
			requirement.Role == infrastructureRoleClusterSecurityGroup:
			if r.EKSClientFactory == nil {
				return nil, fmt.Errorf("EKS client factory is not configured")
			}

			resourceList, err := resolveAWSClusterSecurityGroup(
				ctx,
				r.EKSClientFactory(cfg),
				clusterName,
				requirement,
			)
			if err != nil {
				return nil, err
			}

			resources[requirement.RequirementName] = resourceList

		case requirement.ResourceType == infrastructureResourceTypeNetworkInterface &&
			requirement.Role == infrastructureRoleClusterWorkloadNetwork:
			if r.EC2ClientFactory == nil {
				return nil, fmt.Errorf("EC2 client factory is not configured")
			}

			resourceList, err := resolveAWSClusterWorkloadNetworkInterfaces(
				ctx,
				r.EC2ClientFactory(cfg),
				clusterName,
				requirement,
			)
			if err != nil {
				return nil, err
			}

			resources[requirement.RequirementName] = resourceList

		case requirement.ResourceType == infrastructureResourceTypeLoadBalancer &&
			requirement.Role == infrastructureRoleClusterIngress:
			if r.ELBClientFactory == nil {
				return nil, fmt.Errorf("ELB client factory is not configured")
			}

			resourceList, err := resolveAWSClusterIngressLoadBalancers(
				ctx,
				r.ELBClientFactory(cfg),
				clusterName,
				requirement,
			)
			if err != nil {
				return nil, err
			}

			resources[requirement.RequirementName] = resourceList

		case requirement.ResourceType == infrastructureResourceTypeSecurityGroup &&
			requirement.Role == infrastructureRoleClusterIngress:
			if r.ELBClientFactory == nil {
				return nil, fmt.Errorf("ELB client factory is not configured")
			}
			if r.EC2ClientFactory == nil {
				return nil, fmt.Errorf("EC2 client factory is not configured")
			}

			resourceList, err := resolveAWSClusterIngressSecurityGroups(
				ctx,
				r.ELBClientFactory(cfg),
				r.EC2ClientFactory(cfg),
				clusterName,
				requirement,
			)
			if err != nil {
				return nil, err
			}

			resources[requirement.RequirementName] = resourceList

		default:
			return nil, fmt.Errorf(
				"unsupported AWS infrastructure requirement %q: resourceType=%q role=%q",
				requirement.RequirementName,
				requirement.ResourceType,
				requirement.Role,
			)
		}
	}

	return resources, nil
}

func resolveAWSClusterSecurityGroup(
	ctx context.Context,
	eksClient EKSClient,
	clusterName string,
	requirement platformv1alpha1.InfrastructureRequirement,
) (platformv1alpha1.InfrastructureResourceList, error) {
	output, err := eksClient.DescribeCluster(
		ctx,
		&eks.DescribeClusterInput{
			Name: aws.String(clusterName),
		},
	)
	if err != nil {
		return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
			"describe EKS cluster %q: %w",
			clusterName,
			err,
		)
	}

	if output.Cluster == nil || output.Cluster.ResourcesVpcConfig == nil {
		return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
			"EKS cluster %q does not publish resourcesVpcConfig",
			clusterName,
		)
	}

	securityGroupID := aws.ToString(
		output.Cluster.ResourcesVpcConfig.ClusterSecurityGroupId,
	)
	if securityGroupID == "" {
		return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
			"EKS cluster %q does not publish clusterSecurityGroupId",
			clusterName,
		)
	}

	attributes := map[string]string{
		"clusterName": clusterName,
	}

	if vpcID := aws.ToString(output.Cluster.ResourcesVpcConfig.VpcId); vpcID != "" {
		attributes["vpcId"] = vpcID
	}

	return platformv1alpha1.InfrastructureResourceList{
		Items: []platformv1alpha1.InfrastructureResource{
			{
				Provider:     "aws",
				ResourceType: requirement.ResourceType,
				Role:         requirement.Role,
				ID:           securityGroupID,
				Ownership:    infrastructureOwnershipConfirmed,
				Attributes:   attributes,
			},
		},
	}, nil
}

func resolveAWSClusterWorkloadNetworkInterfaces(
	ctx context.Context,
	ec2Client EC2Client,
	clusterName string,
	requirement platformv1alpha1.InfrastructureRequirement,
) (platformv1alpha1.InfrastructureResourceList, error) {
	resourceList := platformv1alpha1.InfrastructureResourceList{}

	var nextToken *string

	for {
		output, err := ec2Client.DescribeNetworkInterfaces(
			ctx,
			&ec2.DescribeNetworkInterfacesInput{
				Filters: []ec2types.Filter{
					{
						Name: aws.String("tag:eks:eni:owner"),
						Values: []string{
							"amazon-vpc-cni",
						},
					},
					{
						Name: aws.String(
							"tag:cluster.k8s.amazonaws.com/name",
						),
						Values: []string{
							clusterName,
						},
					},
				},
				NextToken: nextToken,
			},
		)
		if err != nil {
			return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
				"describe CNI network interfaces for EKS cluster %q: %w",
				clusterName,
				err,
			)
		}

		for _, networkInterface := range output.NetworkInterfaces {
			networkInterfaceID := aws.ToString(networkInterface.NetworkInterfaceId)
			if networkInterfaceID == "" {
				continue
			}

			attributes := map[string]string{
				"clusterName": clusterName,
			}

			if value := aws.ToString(networkInterface.VpcId); value != "" {
				attributes["vpcId"] = value
			}
			if value := aws.ToString(networkInterface.SubnetId); value != "" {
				attributes["subnetId"] = value
			}
			if networkInterface.Status != "" {
				attributes["status"] = string(networkInterface.Status)
			}
			if value := aws.ToString(networkInterface.PrivateIpAddress); value != "" {
				attributes["privateIpAddress"] = value
			}
			if value := aws.ToString(networkInterface.Description); value != "" {
				attributes["description"] = value
			}
			if networkInterface.Attachment != nil {
				if value := aws.ToString(networkInterface.Attachment.InstanceId); value != "" {
					attributes["instanceId"] = value
				}
			}

			resourceList.Items = append(
				resourceList.Items,
				platformv1alpha1.InfrastructureResource{
					Provider:     "aws",
					ResourceType: requirement.ResourceType,
					Role:         requirement.Role,
					ID:           networkInterfaceID,
					Ownership:    infrastructureOwnershipConfirmed,
					Attributes:   attributes,
				},
			)
		}

		if output.NextToken == nil || aws.ToString(output.NextToken) == "" {
			break
		}

		nextToken = output.NextToken
	}

	return resourceList, nil
}

func resolveAWSClusterIngressLoadBalancers(
	ctx context.Context,
	elbClient ELBClient,
	clusterName string,
	requirement platformv1alpha1.InfrastructureRequirement,
) (platformv1alpha1.InfrastructureResourceList, error) {
	resourceList := platformv1alpha1.InfrastructureResourceList{}
	clusterTagKey := "kubernetes.io/cluster/" + clusterName

	var marker *string

	for {
		output, err := elbClient.DescribeLoadBalancers(
			ctx,
			&elasticloadbalancing.DescribeLoadBalancersInput{
				Marker: marker,
			},
		)
		if err != nil {
			return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
				"describe Classic ELBs for EKS cluster %q: %w",
				clusterName,
				err,
			)
		}

		loadBalancerNames := make(
			[]string,
			0,
			len(output.LoadBalancerDescriptions),
		)
		loadBalancers := make(
			map[string]elbtypes.LoadBalancerDescription,
			len(output.LoadBalancerDescriptions),
		)

		for _, loadBalancer := range output.LoadBalancerDescriptions {
			name := aws.ToString(loadBalancer.LoadBalancerName)
			if name == "" {
				continue
			}

			loadBalancerNames = append(loadBalancerNames, name)
			loadBalancers[name] = loadBalancer
		}

		if len(loadBalancerNames) > 0 {
			tagsOutput, err := elbClient.DescribeTags(
				ctx,
				&elasticloadbalancing.DescribeTagsInput{
					LoadBalancerNames: loadBalancerNames,
				},
			)
			if err != nil {
				return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
					"describe Classic ELB tags for EKS cluster %q: %w",
					clusterName,
					err,
				)
			}

			for _, tagDescription := range tagsOutput.TagDescriptions {
				name := aws.ToString(tagDescription.LoadBalancerName)
				if name == "" {
					continue
				}

				owned := false
				serviceName := ""

				for _, tag := range tagDescription.Tags {
					key := aws.ToString(tag.Key)
					value := aws.ToString(tag.Value)

					switch key {
					case clusterTagKey:
						if value == "owned" {
							owned = true
						}
					case "kubernetes.io/service-name":
						serviceName = value
					}
				}

				if !owned {
					continue
				}

				loadBalancer, found := loadBalancers[name]
				if !found {
					continue
				}

				attributes := map[string]string{
					"clusterName": clusterName,
				}

				if value := aws.ToString(loadBalancer.DNSName); value != "" {
					attributes["dnsName"] = value
				}
				if value := aws.ToString(loadBalancer.VPCId); value != "" {
					attributes["vpcId"] = value
				}
				if len(loadBalancer.Subnets) > 0 {
					attributes["subnets"] = strings.Join(loadBalancer.Subnets, ",")
				}
				if len(loadBalancer.SecurityGroups) > 0 {
					attributes["securityGroups"] = strings.Join(
						loadBalancer.SecurityGroups,
						",",
					)
				}
				if serviceName != "" {
					attributes["serviceName"] = serviceName
				}

				resourceList.Items = append(
					resourceList.Items,
					platformv1alpha1.InfrastructureResource{
						Provider:     "aws",
						ResourceType: requirement.ResourceType,
						Role:         requirement.Role,
						ID:           name,
						Ownership:    infrastructureOwnershipConfirmed,
						Attributes:   attributes,
					},
				)
			}
		}

		if output.NextMarker == nil || aws.ToString(output.NextMarker) == "" {
			break
		}

		marker = output.NextMarker
	}

	return resourceList, nil
}

func resolveAWSClusterIngressSecurityGroups(
	ctx context.Context,
	elbClient ELBClient,
	ec2Client EC2Client,
	clusterName string,
	requirement platformv1alpha1.InfrastructureRequirement,
) (platformv1alpha1.InfrastructureResourceList, error) {
	clusterTagKey := "kubernetes.io/cluster/" + clusterName
	securityGroupIDs := map[string]struct{}{}

	var marker *string

	for {
		output, err := elbClient.DescribeLoadBalancers(
			ctx,
			&elasticloadbalancing.DescribeLoadBalancersInput{
				Marker: marker,
			},
		)
		if err != nil {
			return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
				"describe Classic ELBs for EKS cluster %q: %w",
				clusterName,
				err,
			)
		}

		loadBalancerNames := make(
			[]string,
			0,
			len(output.LoadBalancerDescriptions),
		)
		loadBalancers := make(
			map[string]elbtypes.LoadBalancerDescription,
			len(output.LoadBalancerDescriptions),
		)

		for _, loadBalancer := range output.LoadBalancerDescriptions {
			name := aws.ToString(loadBalancer.LoadBalancerName)
			if name == "" {
				continue
			}

			loadBalancerNames = append(loadBalancerNames, name)
			loadBalancers[name] = loadBalancer
		}

		if len(loadBalancerNames) > 0 {
			tagsOutput, err := elbClient.DescribeTags(
				ctx,
				&elasticloadbalancing.DescribeTagsInput{
					LoadBalancerNames: loadBalancerNames,
				},
			)
			if err != nil {
				return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
					"describe Classic ELB tags for EKS cluster %q: %w",
					clusterName,
					err,
				)
			}

			for _, tagDescription := range tagsOutput.TagDescriptions {
				name := aws.ToString(tagDescription.LoadBalancerName)
				if name == "" {
					continue
				}

				owned := false
				for _, tag := range tagDescription.Tags {
					if aws.ToString(tag.Key) == clusterTagKey &&
						aws.ToString(tag.Value) == "owned" {
						owned = true
						break
					}
				}

				if !owned {
					continue
				}

				loadBalancer, found := loadBalancers[name]
				if !found {
					continue
				}

				for _, securityGroupID := range loadBalancer.SecurityGroups {
					if securityGroupID == "" {
						continue
					}

					securityGroupIDs[securityGroupID] = struct{}{}
				}
			}
		}

		if output.NextMarker == nil || aws.ToString(output.NextMarker) == "" {
			break
		}

		marker = output.NextMarker
	}

	resourceList := platformv1alpha1.InfrastructureResourceList{}
	if len(securityGroupIDs) == 0 {
		return resourceList, nil
	}

	groupIDs := make([]string, 0, len(securityGroupIDs))
	for groupID := range securityGroupIDs {
		groupIDs = append(groupIDs, groupID)
	}

	output, err := ec2Client.DescribeSecurityGroups(
		ctx,
		&ec2.DescribeSecurityGroupsInput{
			GroupIds: groupIDs,
		},
	)
	if err != nil {
		return platformv1alpha1.InfrastructureResourceList{}, fmt.Errorf(
			"describe ingress security groups for EKS cluster %q: %w",
			clusterName,
			err,
		)
	}

	for _, securityGroup := range output.SecurityGroups {
		groupID := aws.ToString(securityGroup.GroupId)
		if groupID == "" {
			continue
		}

		owned := false
		for _, tag := range securityGroup.Tags {
			if aws.ToString(tag.Key) == clusterTagKey &&
				aws.ToString(tag.Value) == "owned" {
				owned = true
				break
			}
		}

		if !owned {
			continue
		}

		attributes := map[string]string{
			"clusterName": clusterName,
		}

		if value := aws.ToString(securityGroup.VpcId); value != "" {
			attributes["vpcId"] = value
		}
		if value := aws.ToString(securityGroup.GroupName); value != "" {
			attributes["groupName"] = value
		}
		if value := aws.ToString(securityGroup.Description); value != "" {
			attributes["description"] = value
		}

		resourceList.Items = append(
			resourceList.Items,
			platformv1alpha1.InfrastructureResource{
				Provider:     "aws",
				ResourceType: requirement.ResourceType,
				Role:         requirement.Role,
				ID:           groupID,
				Ownership:    infrastructureOwnershipConfirmed,
				Attributes:   attributes,
			},
		)
	}

	return resourceList, nil
}
